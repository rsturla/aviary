package osv

// Entry represents a new or modified OSV vulnerability entry from the modified_id.csv file
type Entry struct {
  Timestamp string `json:"timestamp"`
  ID        string `json:"id"`
}
