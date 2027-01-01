package winroute

import (
	"fmt"
	"testing"
)

func TestDetails(t *testing.T) {
	for i := 1; i <= 17; i++ {
		for _, d := range []Detail{{}, {Code: 87}, {Index: 23}, {Code: ^uint32(0), Index: ^uint32(0)}} {
			d.Stage = fmt.Sprintf("R%02d", i)
			base, got, ok := Split("경로 확인 " + d.String())
			if !ok || got != d || base != "경로 확인" {
				t.Errorf("lost detail %v: %v", d, got)
			}
		}
	}
	for _, tag := range []string{"", "[R00]", "[R18]", "[R1]", "[R01] trailing", "[R03 E0]", "[R03 IF0001]", "[R04 E-1]", "[R04 E1 E2]", "[R02 IF1 E3]", "[R03 E4294967296]", "[R01 IF4294967296]", "[R02 E12\n]", "[R01 SSID]", "[R16] [R12]"} {
		if _, _, ok := Split("failure routes " + tag); ok {
			t.Errorf("accepted %q", tag)
		}
	}
}
