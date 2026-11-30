package account

import "msime/core/community/publication"

const maxCommunityCount = 1<<53 - 1

func validCommunityName(value string, max int) bool {
	return publication.ValidName(value, max)
}

func validCommunityDescription(value string) bool {
	return publication.ValidDescription(value)
}
