package gameoftodo

import "testing"

func TestProgression(t *testing.T) {
	for _, test := range []struct {
		xp, step int64
		want     progress
	}{
		{-10, 100, progress{XP: 0, Level: 1, LevelXP: 100, ToNextLevel: 100}},
		{99, 100, progress{XP: 99, Level: 1, LevelXP: 100, IntoLevel: 99, ToNextLevel: 1}},
		{100, 100, progress{XP: 100, Level: 2, LevelXP: 100, ToNextLevel: 100}},
		{255, 75, progress{XP: 255, Level: 4, LevelXP: 75, IntoLevel: 30, ToNextLevel: 45}},
	} {
		if got := progression(test.xp, test.step); got != test.want {
			t.Errorf("progression(%d, %d) = %+v, want %+v", test.xp, test.step, got, test.want)
		}
	}
}
