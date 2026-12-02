package texts

func Welcome(version, buildTime string) string {
	ver := "tanya " + version
	if buildTime != "" {
		ver += "（构建于 " + buildTime + "）"
	}
	return welcomLogo + "\n输入 /help 查看命令   " + ver + "\n\n"
}
