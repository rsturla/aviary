package osv

import "strings"

// Entry represents a new or modified OSV vulnerability entry from the modified_id.csv file
type Entry struct {
  Timestamp  string `json:"timestamp"`
  ID         string `json:"id"`
  Ecosystem  string `json:"ecosystem"`
}

// NewEntry creates a new Entry from a timestamp and raw ID (which may contain ecosystem)
// If the ID contains a "/" it splits it into Ecosystem/ID, otherwise Ecosystem is empty
func NewEntry(timestamp, rawID string) Entry {
  ecosystem := ""
  id := rawID

  if idx := strings.Index(rawID, "/"); idx != -1 {
    ecosystem = rawID[:idx]
    id = rawID[idx+1:]
  }

  return Entry{
    Timestamp: timestamp,
    ID:        id,
    Ecosystem: ecosystem,
  }
}
