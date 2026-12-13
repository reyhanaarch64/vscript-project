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
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	maxHTTPServerRequestBody = 1 << 20
	maxHTTPDebugEventBody    = 8 << 10
	maxDebugHTMLSize         = 2 << 20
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
	req.Header.Set("User-Agent", "geats/0.10.0")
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
		var handlerMu sync.Mutex
		state, err := startHTTPServer(runtime, int(portValue), host, scriptHTTPHandler(args[1], &handlerMu))
		if err != nil {
			return nil, err
		}
		return state, nil
	}
}

func startHTTPServer(runtime *moduleRuntime, port int, host string, handler http.Handler) (*httpServerValue, error) {
	address := net.JoinHostPort(host, strconv.Itoa(port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("failed to start HTTP server at %s: %w", address, err)
	}
	state := &httpServerValue{
		listener: listener,
		done:     make(chan struct{}),
	}
	state.server = &http.Server{
		Handler:           handler,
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

func ServeStaticHTTP(directory, bind string, port int, debug bool, stdout, stderr io.Writer) error {
	if port < 0 || port > 65535 {
		return fmt.Errorf("port must be an integer between 0 and 65535")
	}
	if bind == "" {
		return fmt.Errorf("bind address must not be empty")
	}
	root, err := filepath.Abs(directory)
	if err != nil {
		return fmt.Errorf("cannot resolve directory %q: %w", directory, err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("cannot access directory %q: %w", directory, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("path %q is not a directory", directory)
	}

	logger := &staticServerLogger{stdout: stdout, stderr: stderr}
	runtime := &moduleRuntime{}
	state, err := startHTTPServer(runtime, port, bind, staticFileHandler(root, debug, logger))
	if err != nil {
		return err
	}
	serverHost, serverPort, err := net.SplitHostPort(state.listener.Addr().String())
	if err != nil {
		return errors.Join(err, state.Close())
	}
	if serverHost == "" {
		serverHost = "0.0.0.0"
	}
	serverURL := (&url.URL{Scheme: "http", Host: net.JoinHostPort(serverHost, serverPort)}).String() + "/"
	if err := logger.logf(false, "Serving HTTP on %s port %s (%s) ...\n", serverHost, serverPort, serverURL); err != nil {
		return errors.Join(err, state.Close())
	}
	return runtime.waitForServers()
}

type staticServerLogger struct {
	stdout   io.Writer
	stderr   io.Writer
	stdoutMu sync.Mutex
	stderrMu sync.Mutex
}

func (l *staticServerLogger) logf(isError bool, format string, args ...interface{}) error {
	writer, mu := l.stdout, &l.stdoutMu
	if isError {
		writer, mu = l.stderr, &l.stderrMu
	}
	if writer == nil {
		writer = io.Discard
	}
	mu.Lock()
	defer mu.Unlock()
	_, err := fmt.Fprintf(writer, format, args...)
	return err
}

func staticFileHandler(root string, debug bool, logger *staticServerLogger) http.Handler {
	files := http.FileServer(http.Dir(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if debug && r.URL.Path == "/__geats_debug" {
			receiveBrowserDebugEvent(w, r, logger)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			logStaticRequest(logger, r, http.StatusMethodNotAllowed)
			return
		}
		if debug {
			r.Header.Del("If-Modified-Since")
			r.Header.Del("If-None-Match")
		}
		response := &staticResponseWriter{ResponseWriter: w}
		if debug && r.Method == http.MethodGet && r.Header.Get("Range") == "" {
			instrumented := &debugHTMLResponseWriter{ResponseWriter: response, request: r}
			files.ServeHTTP(instrumented, r)
			instrumented.finish()
		} else {
			files.ServeHTTP(response, r)
		}
		logStaticRequest(logger, r, response.statusCode())
	})
}

type staticResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *staticResponseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *staticResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *staticResponseWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

type debugHTMLResponseWriter struct {
	http.ResponseWriter
	request *http.Request
	status  int
	body    bytes.Buffer
	passed  bool
}

func (w *debugHTMLResponseWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *debugHTMLResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if !strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Type")), "text/html") {
		w.passThrough()
		return w.ResponseWriter.Write(body)
	}
	if w.body.Len()+len(body) > maxDebugHTMLSize {
		w.passThrough()
		return w.ResponseWriter.Write(body)
	}
	return w.body.Write(body)
}

func (w *debugHTMLResponseWriter) passThrough() {
	if w.passed {
		return
	}
	w.passed = true
	w.ResponseWriter.WriteHeader(w.status)
	if w.body.Len() > 0 {
		_, _ = w.ResponseWriter.Write(w.body.Bytes())
		w.body.Reset()
	}
}

func (w *debugHTMLResponseWriter) finish() {
	if w.passed {
		return
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.status == http.StatusOK && strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Type")), "text/html") {
		w.Header().Del("Content-Length")
		w.Header().Del("ETag")
	}
	w.ResponseWriter.WriteHeader(w.status)
	if w.request.Method != http.MethodHead && w.body.Len() > 0 {
		body := w.body.Bytes()
		if w.status == http.StatusOK && strings.HasPrefix(strings.ToLower(w.Header().Get("Content-Type")), "text/html") {
			body = injectBrowserDebugScript(body)
		}
		_, _ = w.ResponseWriter.Write(body)
	}
}

func injectBrowserDebugScript(body []byte) []byte {
	index := bytes.LastIndex(bytes.ToLower(body), []byte("</body>"))
	if index < 0 {
		result := make([]byte, 0, len(body)+len(browserDebugScript))
		result = append(result, body...)
		return append(result, browserDebugScript...)
	}
	result := make([]byte, 0, len(body)+len(browserDebugScript))
	result = append(result, body[:index]...)
	result = append(result, browserDebugScript...)
	return append(result, body[index:]...)
}

type browserDebugEvent struct {
	Type       string `json:"type"`
	Message    string `json:"message"`
	URL        string `json:"url"`
	Method     string `json:"method"`
	Status     int    `json:"status"`
	DurationMS int64  `json:"durationMs"`
	Line       int    `json:"line"`
	Column     int    `json:"column"`
}

func receiveBrowserDebugEvent(w http.ResponseWriter, r *http.Request, logger *staticServerLogger) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.ContentLength > maxHTTPDebugEventBody {
		http.Error(w, "debug event is too large", http.StatusRequestEntityTooLarge)
		return
	}
	if contentType := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		http.Error(w, "debug events must use application/json", http.StatusUnsupportedMediaType)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxHTTPDebugEventBody+1))
	if err != nil || len(body) > maxHTTPDebugEventBody {
		http.Error(w, "debug event is too large", http.StatusRequestEntityTooLarge)
		return
	}
	var event browserDebugEvent
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&event); err != nil {
		http.Error(w, "invalid debug event", http.StatusBadRequest)
		return
	}
	if decoder.Decode(new(interface{})) != io.EOF {
		http.Error(w, "invalid debug event", http.StatusBadRequest)
		return
	}
	if !validBrowserDebugEvent(event.Type) {
		http.Error(w, "unsupported debug event type", http.StatusBadRequest)
		return
	}
	event.Message = sanitizeDebugText(event.Message, 1000)
	event.URL = sanitizeDebugText(strings.SplitN(event.URL, "?", 2)[0], 300)
	event.Method = sanitizeDebugText(event.Method, 12)

	isError := event.Type == "error" || event.Type == "unhandledrejection" ||
		event.Type == "console.error" || event.Type == "console.warn" ||
		event.Type == "network.error"
	var line string
	switch event.Type {
	case "fetch", "xhr", "network.error":
		line = fmt.Sprintf("[browser %s] %s %s -> %d (%dms)", event.Type, event.Method, event.URL, event.Status, event.DurationMS)
		if event.Message != "" {
			line += ": " + event.Message
		}
	case "error", "unhandledrejection":
		line = fmt.Sprintf("[browser %s] %s", event.Type, event.Message)
		if event.URL != "" {
			line += fmt.Sprintf(" at %s:%d:%d", event.URL, event.Line, event.Column)
		}
	default:
		line = fmt.Sprintf("[browser %s] %s", event.Type, event.Message)
	}
	if err := logger.logf(isError, "%s\n", line); err != nil {
		http.Error(w, "failed to record debug event", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validBrowserDebugEvent(kind string) bool {
	switch kind {
	case "error", "unhandledrejection", "console.log", "console.error", "console.warn", "fetch", "xhr", "network.error":
		return true
	default:
		return false
	}
}

func sanitizeDebugText(value string, limit int) string {
	var out strings.Builder
	for _, char := range value {
		if char == '\n' {
			out.WriteString(`\n`)
		} else if char == '\r' {
			out.WriteString(`\r`)
		} else if char >= 0x20 && char != 0x7f && char != 0x1b {
			out.WriteRune(char)
		}
		if out.Len() >= limit {
			out.WriteString("...")
			break
		}
	}
	return out.String()
}

func logStaticRequest(logger *staticServerLogger, r *http.Request, status int) {
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = r.RemoteAddr
	}
	requestLine := strings.Join([]string{r.Method, r.URL.RequestURI(), r.Proto}, " ")
	_ = logger.logf(false, "%s - - [%s] %s %d -\n", remoteHost, time.Now().Format("02/Jan/2006 15:04:05"), strconv.Quote(requestLine), status)
}

const browserDebugScript = `<script>
(() => {
  const endpoint = "/__geats_debug";
  const safeURL = value => {
    try { return new URL(value, location.href).pathname; }
    catch { return String(value).split("?")[0].slice(0, 300); }
  };
  const report = event => {
    try {
      const body = JSON.stringify(event);
      if (body.length <= 8000) navigator.sendBeacon(endpoint, new Blob([body], { type: "application/json" }));
    } catch {}
  };
  const stringify = values => values.map(value => {
    if (typeof value === "string") return value;
    try { return JSON.stringify(value) ?? String(value); }
    catch { return String(value); }
  }).join(" ").slice(0, 1000);
  for (const method of ["log", "warn", "error"]) {
    const original = console[method];
    console[method] = function (...values) {
      original.apply(this, values);
      report({ type: "console." + method, message: stringify(values) });
    };
  }
  addEventListener("error", event => {
    if (event.target && event.target !== window) {
      const resource = event.target.src || event.target.href;
      report({
        type: "network.error", method: "GET", url: safeURL(resource || location.href),
        status: 0, message: "resource load failed"
      });
      return;
    }
    report({
      type: "error", message: event.message || "script error",
      url: safeURL(event.filename || location.href), line: event.lineno, column: event.colno
    });
  }, true);
  addEventListener("unhandledrejection", event => report({
    type: "unhandledrejection", message: String(event.reason).slice(0, 1000)
  }));
  const originalFetch = window.fetch;
  window.fetch = function (input, init) {
    const request = input instanceof Request ? input : null;
    const method = String(init?.method || request?.method || "GET").toUpperCase();
    const path = safeURL(typeof input === "string" || input instanceof URL ? input : input.url);
    const started = performance.now();
    return originalFetch.apply(this, arguments).then(response => {
      report({
        type: response.status >= 400 ? "network.error" : "fetch",
        method, url: path, status: response.status,
        durationMs: Math.round(performance.now() - started)
      });
      return response;
    }, error => {
      report({
        type: "network.error", method, url: path, status: 0,
        durationMs: Math.round(performance.now() - started), message: String(error).slice(0, 500)
      });
      throw error;
    });
  };
  const originalOpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url) {
    this.__geatsDebugRequest = { method: String(method).toUpperCase(), url: safeURL(url), started: 0 };
    return originalOpen.apply(this, arguments);
  };
  const originalSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.send = function () {
    const request = this.__geatsDebugRequest;
    if (request) {
      request.started = performance.now();
      this.addEventListener("loadend", () => report({
        type: this.status >= 400 || this.status === 0 ? "network.error" : "xhr",
        method: request.method, url: request.url, status: this.status,
        durationMs: Math.round(performance.now() - request.started)
      }), { once: true });
    }
    return originalSend.apply(this, arguments);
  };
})();
</script>`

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
