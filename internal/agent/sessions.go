package agent

// AllSessions lists sessions from every detected harness in display order.
// A harness whose session store cannot be read is skipped so one broken agent
// does not hide the others.
func AllSessions(repoRoot string) []Session {
	var sessions []Session
	for _, h := range Detected() {
		found, err := h.ListSessions(repoRoot)
		if err != nil {
			continue
		}
		for _, s := range found {
			s.AgentID = h.ID()
			sessions = append(sessions, s)
		}
	}
	sortSessions(sessions)
	return sessions
}
