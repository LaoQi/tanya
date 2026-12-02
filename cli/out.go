package cli

// Out 是一次性子命令的输出面：只取终端前台的最小写出口，*repl.streams 天然满足。
type Out interface {
	Print(text string)
}
