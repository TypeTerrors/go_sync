package downloadmodel

// Delivery separates the local file from verification on other devices.
// Holders are authenticated device IDs, not propagated progress reports.
type Delivery struct {
	Shared  bool     `json:"shared,omitempty"`
	Holders []string `json:"holders,omitempty"`
	Pending int      `json:"pending,omitempty"`
	Offline int      `json:"offline,omitempty"`
	// Missing counts specifically selected or routed receivers that have
	// not independently proved a published copy, even in a summary.
	Missing int `json:"missing,omitempty"`
}

func (d Delivery) Confirmed() bool {
	return len(d.Holders) > 0 && d.Missing == 0
}

type ExitReport struct {
	Detached    bool `json:"detach,omitempty"`
	Unfinished  int  `json:"unfinished,omitempty"`
	Unconfirmed int  `json:"unconfirmed,omitempty"`
	Delivered   int  `json:"delivered,omitempty"`
	Local       int  `json:"local,omitempty"`
}

func (r ExitReport) CanExit() bool {
	return r.Detached || r.Unfinished == 0 && r.Unconfirmed == 0
}
