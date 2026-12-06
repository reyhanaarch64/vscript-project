package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	maxHTTPServerRequestBody = 1 << 20
	defaultHTTPResponseLimit = 16 << 20
	maxHTTPResponseLimit     = 64 << 20
	defaultHTTPClientTimeout = 60 * time.Second
	maxHTTPClientTimeout     = 5 * time.Minute
)

type httpServerValue struct {
	server    *http.Server
	listener  net.Listener
	done      chan struct{}
	mu        sync.RWMutex
	serveErr  error
	closeOnce sync.Once
	closeErr  error
}

func httpReqBuiltin(a []interface{}) (interface{}, error) {
	if len(a) < 2 || len(a) > 5 {
		return nil, fmt.Errorf("std.HttpReq(method, url, body?, headers?, options?) requires 2 to 5 arguments")
	}
	method := strings.ToUpper(formatValue(a[0]))
	url := formatValue(a[1])
	timeout, responseLimit, err := httpClientOptions(a)
	if err != nil {
		return nil, err
	}
	var bodyBytes []byte
	contentType := ""
	if len(a) > 2 && a[2] != nil {
		switch a[2].(type) {
		case map[string]interface{}, []interface{}, *geatsArray:
			encoded, err := json.Marshal(a[2])
			if err != nil {
				return nil, err
			}
			bodyBytes, contentType = encoded, "application/json"
		default:
			bodyBytes = []byte(formatValue(a[2]))
		}
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "geats/0.4.0")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if len(a) > 3 {
		headers, ok := a[3].(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("std.HttpReq headers must be an object")
		}
		for key, value := range headers {
			req.Header.Set(key, formatValue(value))
		}
	}
	if bodyBytes != nil && req.Header.Get("Content-Type") == "" && method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(responseLimit)+1))
	if err != nil {
		return nil, err
	}
	if len(body) > responseLimit {
		return nil, fmt.Errorf("HTTP response body exceeds the %d-byte limit", responseLimit)
	}
	headers := make(map[string]interface{}, len(res.Header))
	for key, values := range res.Header {
		if len(values) > 0 {
			headers[strings.ToLower(key)] = values[0]
		}
	}
	return map[string]interface{}{
		"status":       float64(res.StatusCode),
		"body":         string(body),
		"ok":           res.StatusCode >= 200 && res.StatusCode < 300,
		"headers":      headers,
		"headerValues": allHeaderValues(res.Header),
	}, nil
}

func httpClientOptions(args []interface{}) (time.Duration, int, error) {
	timeout := defaultHTTPClientTimeout
	responseLimit := defaultHTTPResponseLimit
	if len(args) < 5 {
		return timeout, responseLimit, nil
	}
	options, ok := args[4].(map[string]interface{})
	if !ok {
		return 0, 0, fmt.Errorf("std.HttpReq options must be an object")
	}
	for name := range options {
		if name != "timeoutMs" && name != "maxResponseBytes" {
			return 0, 0, fmt.Errorf("unknown std.HttpReq option %q", name)
		}
	}
	if value, ok := options["timeoutMs"]; ok {
		milliseconds, err := positiveOptionInteger(value, "timeoutMs", int(maxHTTPClientTimeout/time.Millisecond))
		if err != nil {
			return 0, 0, err
		}
		timeout = time.Duration(milliseconds) * time.Millisecond
	}
	if value, ok := options["maxResponseBytes"]; ok {
		limit, err := positiveOptionInteger(value, "maxResponseBytes", maxHTTPResponseLimit)
		if err != nil {
			return 0, 0, err
		}
		responseLimit = limit
	}
	return timeout, responseLimit, nil
}

func positiveOptionInteger(value interface{}, name string, maximum int) (int, error) {
	if !isNumeric(value) {
		return 0, fmt.Errorf("std.HttpReq option %s must be an integer between 1 and %d", name, maximum)
	}
	number, err := numericValue(value)
	if err != nil {
		return 0, fmt.Errorf("std.HttpReq option %s must be an integer between 1 and %d", name, maximum)
	}
	integer, ok := exactIntFromFloat(number)
	if !ok || integer < 1 || integer > maximum {
		return 0, fmt.Errorf("std.HttpReq option %s must be an integer between 1 and %d", name, maximum)
	}
	return integer, nil
}

func httpServerBuiltin(runtime *moduleRuntime) func([]interface{}) (interface{}, error) {
	return func(args []interface{}) (interface{}, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, fmt.Errorf("std.HttpServer(port, handler, host?) requires 2 or 3 arguments")
		}
		portValue, err := numericValue(args[0])
		if err != nil || math.IsNaN(portValue) || math.IsInf(portValue, 0) ||
			portValue < 0 || portValue > 65535 || math.Trunc(portValue) != portValue {
			return nil, fmt.Errorf("std.HttpServer port must be an integer between 0 and 65535")
		}
		switch args[1].(type) {
		case *Function, func([]interface{}) (interface{}, error):
		default:
			return nil, fmt.Errorf("std.HttpServer handler must be a function")
		}
		host := "127.0.0.1"
		if len(args) == 3 {
			host = formatValue(args[2])
			if host == "" {
				return nil, fmt.Errorf("std.HttpServer host must not be empty")
			}
		}
		listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(int(portValue))))
		if err != nil {
			return nil, fmt.Errorf("failed to start HTTP server at %s: %w", net.JoinHostPort(host, strconv.Itoa(int(portValue))), err)
		}
		state := &httpServerValue{
			listener: listener,
			done:     make(chan struct{}),
		}
		var handlerMu sync.Mutex
		state.server = &http.Server{
			Handler:           scriptHTTPHandler(args[1], &handlerMu),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			MaxHeaderBytes:    1 << 20,
		}
		runtime.servers = append(runtime.servers, state)
		go func() {
			err := state.server.Serve(listener)
			state.mu.Lock()
			state.serveErr = err
			state.mu.Unlock()
			close(state.done)
		}()
		return state, nil
	}
}

func scriptHTTPHandler(handler interface{}, handlerMu *sync.Mutex) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxHTTPServerRequestBody+1))
		if err != nil {
			http.Error(w, "failed to read request body", http.StatusBadRequest)
			return
		}
		if len(body) > maxHTTPServerRequestBody {
			http.Error(w, "request body is too large", http.StatusRequestEntityTooLarge)
			return
		}

		request := map[string]interface{}{
			"method":       r.Method,
			"path":         r.URL.Path,
			"rawQuery":     r.URL.RawQuery,
			"query":        firstQueryValues(r.URL.Query()),
			"headers":      firstHeaderValues(r.Header),
			"headerValues": allHeaderValues(r.Header),
			"body":         string(body),
			"remoteAddr":   r.RemoteAddr,
		}
		handlerMu.Lock()
		result, callErr := invokeHTTPHandler(handler, request)
		handlerMu.Unlock()
		if callErr != nil {
			fmt.Fprintf(os.Stderr, "geats: HttpServer handler error: %s\n", FormatError(callErr))
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		response, responseErr := normalizeHTTPResponse(result)
		if responseErr != nil {
			responseErr = httpHandlerError(responseErr, handler)
			fmt.Fprintf(os.Stderr, "geats: HttpServer response error: %s\n", FormatError(responseErr))
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		for key, value := range response.headers {
			w.Header().Set(key, value)
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		w.WriteHeader(response.status)
		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, response.body)
		}
	})
}

func invokeHTTPHandler(handler interface{}, request map[string]interface{}) (result interface{}, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = recoveredRuntimeError(recovered, "")
		}
	}()
	var caller *Env
	if fn, ok := handler.(*Function); ok {
		caller = NewEnv(nil)
		if fn.Closure != nil {
			caller.runtime = fn.Closure.runtime
		}
	}
	return callValue(handler, []interface{}{request}, caller, SourcePosition{})
}

func httpHandlerError(err error, handler interface{}) error {
	err = libraryCallError(err)
	fn, ok := handler.(*Function)
	if !ok {
		return err
	}
	var diagnostic *DiagnosticError
	if !errors.As(err, &diagnostic) {
		return err
	}
	position := fn.Position
	if diagnostic.Position.Line > 0 {
		position = diagnostic.Position
	}
	return &DiagnosticError{
		Position: position,
		Kind:     diagnostic.Kind,
		Message:  diagnostic.Message,
		Stack: []CallFrame{{
			Function:    fn.Name,
			Declaration: fn.Position,
		}},
	}
}

type normalizedHTTPResponse struct {
	status  int
	body    string
	headers map[string]string
}

func normalizeHTTPResponse(value interface{}) (normalizedHTTPResponse, error) {
	response := normalizedHTTPResponse{
		status:  http.StatusOK,
		headers: map[string]string{},
	}
	switch result := value.(type) {
	case string:
		response.body = result
	case map[string]interface{}:
		if status, ok := result["status"]; ok {
			n, err := numericValue(status)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) ||
				n < 100 || n > 599 || math.Trunc(n) != n {
				return normalizedHTTPResponse{}, fmt.Errorf("response status must be an integer between 100 and 599")
			}
			response.status = int(n)
		}
		if body, ok := result["body"]; ok && body != nil {
			response.body = formatValue(body)
		}
		if headers, ok := result["headers"]; ok {
			values, ok := headers.(map[string]interface{})
			if !ok {
				return normalizedHTTPResponse{}, fmt.Errorf("response headers must be an object")
			}
			for key, value := range values {
				response.headers[key] = formatValue(value)
			}
		}
	case nil:
	default:
		return normalizedHTTPResponse{}, fmt.Errorf("HTTP handler must return a string, response object, or null")
	}
	return response, nil
}

func firstQueryValues(values map[string][]string) map[string]interface{} {
	out := make(map[string]interface{}, len(values))
	for key, items := range values {
		if len(items) > 0 {
			out[key] = items[0]
		}
	}
	return out
}

func firstHeaderValues(headers http.Header) map[string]interface{} {
	out := make(map[string]interface{}, len(headers))
	for key, values := range headers {
		if len(values) > 0 {
			out[strings.ToLower(key)] = values[0]
		}
	}
	return out
}

func allHeaderValues(headers http.Header) map[string]interface{} {
	out := make(map[string]interface{}, len(headers))
	for key, values := range headers {
		items := make([]interface{}, len(values))
		for i, value := range values {
			items[i] = value
		}
		out[strings.ToLower(key)] = newGeatsArray(items)
	}
	return out
}

func (s *httpServerValue) property(name string) interface{} {
	switch name {
	case "address":
		return s.listener.Addr().String()
	case "port":
		_, port, err := net.SplitHostPort(s.listener.Addr().String())
		if err != nil {
			return nil
		}
		value, _ := strconv.Atoi(port)
		return float64(value)
	case "close":
		return func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("server.close() does not accept arguments")
			}
			return nil, s.Close()
		}
	default:
		return nil
	}
}

func (s *httpServerValue) Close() error {
	s.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.closeErr = s.server.Shutdown(ctx)
		if s.closeErr != nil {
			_ = s.server.Close()
		}
		<-s.done
		s.mu.RLock()
		serveErr := s.serveErr
		s.mu.RUnlock()
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) && s.closeErr == nil {
			s.closeErr = serveErr
		}
	})
	return s.closeErr
}

func (s *httpServerValue) isRunning() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func (s *httpServerValue) unexpectedServeError() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.serveErr != nil && !errors.Is(s.serveErr, http.ErrServerClosed) {
		return s.serveErr
	}
	return nil
}

func (r *moduleRuntime) waitForServers() error {
	var active []*httpServerValue
	for _, server := range r.servers {
		if server.isRunning() {
			active = append(active, server)
		}
	}
	if len(active) == 0 {
		return nil
	}

	allDone := make(chan struct{})
	go func() {
		for _, server := range active {
			<-server.done
		}
		close(allDone)
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
		return r.closeServers()
	case <-allDone:
		for _, server := range active {
			if err := server.unexpectedServeError(); err != nil {
				return fmt.Errorf("HTTP server stopped: %w", err)
			}
		}
		return nil
	}
}

func (r *moduleRuntime) closeServers() error {
	var errs []error
	for i := len(r.servers) - 1; i >= 0; i-- {
		if err := r.servers[i].Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
