// Pure timestamp formatting helpers from stdlib time (used by referral/v1 Render).

assume pure func time.Unix(sec int64, nsec int64) time.Time
assume pure func (t time.Time) UTC() time.Time
assume pure func (t time.Time) Format(layout string) string
  ensures len(result) >= 0
