package main

import "time"

// acCheckInterval is how often the charger state is read while armed. An
// unplugged charger is reported at most this much later.
const acCheckInterval = 5 * time.Second

// acWatcher reports a charger unplugged while macguard is armed. Unarmed it
// reads nothing: each read starts a pmset process, and there is nothing to
// report. The first reading after arming only sets the starting point, so a
// charger already unplugged before arming raises no alarm.
type acWatcher struct {
	known   bool      // last holds a reading taken since arming
	last    bool      // charger state at the last reading
	checked time.Time // time of the last reading
}

// step reads the charger state when a reading is due. checked says whether
// it read, ac is the reading and unplugged reports a change from charger to
// battery since the previous reading.
func (w *acWatcher) step(armed bool, now time.Time, read func() bool) (checked, ac, unplugged bool) {
	if !armed {
		w.known = false
		return false, false, false
	}
	if w.known && now.Sub(w.checked) < acCheckInterval {
		return false, false, false
	}
	ac = read()
	unplugged = w.known && w.last && !ac
	w.known, w.last, w.checked = true, ac, now
	return true, ac, unplugged
}
