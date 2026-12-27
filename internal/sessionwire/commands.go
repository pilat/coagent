package sessionwire

const (
	// HelpCommand asks the loop for its session's commands and skills.
	HelpCommand = "/help"
	// StatusCommand asks for the host's session snapshot.
	StatusCommand = "/status"
	// SchedulesCommand asks for the host's schedule snapshot.
	SchedulesCommand = "/schedules"
	// CompactCommand requests a checkpoint rather than ordinary model work.
	CompactCommand = "/compact"
)

// IsLoopCommand identifies inputs the loop may settle as handled commands.
func IsLoopCommand(command string) bool {
	return command == HelpCommand || command == StatusCommand ||
		command == SchedulesCommand || command == CompactCommand
}
