package scummvm

import (
	"reflect"
	"testing"
)

// Captured from real `scummvm --detect --recursive --path=/data/Games` output.
const detectOut = `WARNING: Director fallback detection int name: Projector!
Matched game IDs for the hollywood engine: hollywood-win-fallback

GameID                         Description                                                Full Path
------------------------------ ---------------------------------------------------------- ---------------------------------------------------------
director:director              Macromedia Director Game (D8.00/Windows)                   /data/Games/HMonsters-full-iso/MONSTERS
director:director              Macromedia Director Game (D8.00/Windows)                   /data/Games/HMonsters-full-iso/MONSTERS/Monsters
hollywood:hollywood            Hollywood Monsters (1st edition/Windows/Spanish)           /data/Games/HMonsters-full-iso/MONSTERS/Monsters
scumm:comi                     The Curse of Monkey Island (Windows/Spanish)               /data/My Games/comi
`

func TestDetectBest(t *testing.T) {
	got := Best(parseDetect(detectOut))
	want := []Match{
		{"hollywood:hollywood", "Hollywood Monsters (1st edition/Windows/Spanish)", "/data/Games/HMonsters-full-iso/MONSTERS/Monsters"},
		{"scumm:comi", "The Curse of Monkey Island (Windows/Spanish)", "/data/My Games/comi"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestParseTargets(t *testing.T) {
	ts, err := parseTargets([]byte("Default config file created\n" + `{"comi-es":{"description":"The Curse of Monkey Island","engineId":"scumm","gameId":"comi"}}`))
	if err != nil || len(ts) != 1 || ts[0].Name != "comi-es" || ts[0].GameID != "comi" {
		t.Fatalf("got %+v, %v", ts, err)
	}
}
