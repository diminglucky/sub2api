package repository

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAnnouncementEmailRecipientChunksSplitsLargeCampaign(t *testing.T) {
	recipients := make([]string, 401)
	for i := range recipients {
		recipients[i] = fmt.Sprintf("user%d@example.com", i)
	}

	chunks := announcementEmailRecipientChunks(recipients)

	require.Len(t, chunks, 3)
	require.Len(t, chunks[0], 200)
	require.Len(t, chunks[1], 200)
	require.Len(t, chunks[2], 1)
	require.Equal(t, recipients[0], chunks[0][0])
	require.Equal(t, recipients[400], chunks[2][0])
}
