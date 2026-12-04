package engine

import "testing"

func TestTopLevelReturnReturnsError(t *testing.T) {
	if err := Run(`return 1;`, "return-test.gts"); err == nil {
		t.Fatal("return di luar fungsi seharusnya error")
	}
}

func TestLoopControlCannotEscapeFunction(t *testing.T) {
	if err := Run(`function bad() { break; } bad();`, "break-test.gts"); err == nil {
		t.Fatal("break dari fungsi seharusnya error")
	}
	if err := Run(`function bad() { continue; } bad();`, "continue-test.gts"); err == nil {
		t.Fatal("continue dari fungsi seharusnya error")
	}
}
