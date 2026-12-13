//go:build !linux

package pathguard

func nestedMount(base, name string) (bool, error) { return false, nil }
