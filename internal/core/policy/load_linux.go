package policy

func Load() (Rules, error) {
	return readFile("/etc/onepage-office/policy.json")
}
