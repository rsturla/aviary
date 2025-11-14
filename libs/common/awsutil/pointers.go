package awsutil

// StringPtr returns a pointer to the given string value
func StringPtr(s string) *string {
  return &s
}

// BoolPtr returns a pointer to the given bool value
func BoolPtr(b bool) *bool {
  return &b
}

// Int32Ptr returns a pointer to the given int32 value
func Int32Ptr(i int32) *int32 {
  return &i
}

// Int64Ptr returns a pointer to the given int64 value
func Int64Ptr(i int64) *int64 {
  return &i
}
