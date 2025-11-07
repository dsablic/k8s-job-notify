package message

import (
	"fmt"
)

func JobSuccess(clusterName, jobName string, timeSinceCompletion float64) string {
	return "*" + clusterName + ":" + jobName + "* succeeded " + fmt.Sprintf("%.1f", timeSinceCompletion) + " minutes ago :tada:"
}

func JobFailure(clusterName, jobName string, message string, logs string) string {
	var result string
	if len(message) > 0 {
		result = "*" + clusterName + ":" + jobName + "* " + message
	} else {
		result = "*" + clusterName + ":" + jobName + "* failed :alert:"
	}

	// Append logs if provided
	if len(logs) > 0 {
		result += "\n\n```\n" + logs + "```"
	}

	// Check if message exceeds Slack's limit (approximately 40KB)
	// Truncate if necessary
	const maxSlackMessageSize = 35000 // Leave buffer for Slack formatting
	if len(result) > maxSlackMessageSize {
		truncateAt := maxSlackMessageSize - 200 // Leave room for truncation message
		result = result[:truncateAt] + "\n\n... (logs truncated due to size)\n```"
	}

	return result
}
