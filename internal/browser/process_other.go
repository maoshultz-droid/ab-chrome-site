//go:build !windows

package browser

import "github.com/chromedp/chromedp"

func processOptions(opts []chromedp.ExecAllocatorOption) []chromedp.ExecAllocatorOption { return opts }
