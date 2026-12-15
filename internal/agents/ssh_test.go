package agents

import "testing"

func TestSSHValidation(t *testing.T) {
	for _, profile := range []SSH{{Host: "-oProxyCommand=x"}, {Host: "test", Agent: "foo; echo"}, {Host: "dev", Forward: "0:70000"}, {Host: "qa", Session: "a;echo"}, {Host: "qa", Forward: "0.0.0.0:5000:5000"}} {
		if _, err := profile.Command(); err == nil {
			t.Fatal(profile)
		}
	}
}
