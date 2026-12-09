package policy

func Load() (Rules, error) {
	return readFile("/etc/gooffice/policy.json")
}
