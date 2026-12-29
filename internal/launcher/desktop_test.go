package launcher

import "testing"

func TestRunDesktopLauncherIgnoresNormalExecutable(t *testing.T) {
	handled, err := RunDesktopLauncher()

	if err != nil {
		t.Fatal(err)
	}

	if handled {
		t.Skip("test executable is running in desktop launcher mode")
	}
}
