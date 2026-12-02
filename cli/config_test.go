package cli

import "testing"

func TestRunConfigOutputsText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"原样输出", "a: 1\nb: 2\n", "a: 1\nb: 2\n"},
		{"补齐末尾换行", "a: 1", "a: 1\n"},
		{"空文本不输出", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := &captureOut{}
			RunConfig(out, c.in)
			if got := out.String(); got != c.want {
				t.Errorf("输出 = %q want %q", got, c.want)
			}
		})
	}
}
