package users

import (
	"strings"
	"testing"
)

func TestPasswordRules(t *testing.T) {
	for _, tc := range []struct {
		name, password string
		ok             bool
	}{
		{"9 characters", "kx7-vq2-z", false},
		{"10 characters", "kx7-vq2-zp", true},
		{"128 characters", strings.Repeat("kx7-", 32), true},
		{"129 characters", strings.Repeat("kx7-", 32) + "z", false},
		{"9 non-Latin characters", strings.Repeat("گ", 9), false},
		{"10 non-Latin characters", strings.Repeat("گ", 10), true},
		{"common", "1234567890", false},
		{"common in another letter case", "BasketBall", false},
	} {
		if problem := passwordProblem(tc.password); (problem == "") != tc.ok {
			t.Errorf("%s: problem = %q", tc.name, problem)
		}
	}
}
