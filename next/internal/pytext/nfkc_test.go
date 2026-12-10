package pytext

import (
	"encoding/json"
	"os"
	"testing"
)

func TestNFKCFoldsAsPythonDoes(t *testing.T) {
	data, err := os.ReadFile("testdata/nfkc.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][2]string
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := NFKC(c[0]); got != c[1] {
			t.Errorf("NFKC(%+q) = %+q, want %+q", c[0], got, c[1])
		}
	}
}

func TestSquashDropsSpaceAndPrivateUse(t *testing.T) {
	if got := Squash(" Ａ　ﾊﾞ\n1 "); got != "Aバ1" {
		t.Errorf("got %q", got)
	}
}
