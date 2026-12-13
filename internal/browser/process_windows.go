package browser

import (
	"os/exec"
	"syscall"

	"github.com/chromedp/chromedp"
)

func configureProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}

// Preserve chromedp's pipe handles. Let the controller handle Ctrl+C and
// close only its own browser over CDP.
func processOptions(opts []chromedp.ExecAllocatorOption) []chromedp.ExecAllocatorOption {
	return append(opts, chromedp.Flag("disable-background-mode", true), chromedp.ModifyCmdFunc(configureProcess))
}
