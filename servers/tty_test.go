package servers

import "testing"

func TestTTYCommand(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{`java -jar "server file.jar" ""`, `'java' '-jar' 'server file.jar' ''`},
		{`sh -c "echo one && echo two"`, `'sh' '-c' 'echo one && echo two'`},
		{`program "a'b" "value;echo"`, `'program' 'a'"'"'b' 'value;echo'`},
	}
	for _, tt := range tests {
		got, err := ttyCommand(tt.input)
		if err != nil || got != tt.want {
			t.Errorf("ttyCommand(%q) = %q, %v; want %q", tt.input, got, err, tt.want)
		}
	}
	if _, err := ttyCommand("  "); err == nil {
		t.Error("ttyCommand accepted an empty command")
	}
}
