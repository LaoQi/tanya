// Package tests 承载 tanya 的跨包与端到端用例：需要真终端（readline.Console × run_shell）
// 或真 shell 交互（vbash）；单包行为测试由各包自己的 _test.go 承载（Go 的测试文件与包同目录）。
// 测试文件按平台打标签，本文件只用于让该包在所有平台都存在（交叉检查要为每个包编译测试二进制）。
package tests
