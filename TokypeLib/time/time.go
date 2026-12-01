package timelib

import "time"

func Now() int64                            { return time.Now().Unix() }
func NowMs() int64                          { return time.Now().UnixMilli() }
func Sleep(ms int64)                        { time.Sleep(time.Duration(ms) * time.Millisecond) }
func Unix(sec, nsec int64) int64            { return time.Unix(sec, nsec).Unix() }
func Format(ts int64, layout string) string { return time.Unix(ts, 0).Format(layout) }

func Parse(s, layout string) int64 {
	t, err := time.Parse(layout, s)
	if err != nil {
		return 0
	}
	return t.Unix()
}

func Year(ts int64) int64    { return int64(time.Unix(ts, 0).Year()) }
func Month(ts int64) int64   { return int64(time.Unix(ts, 0).Month()) }
func Day(ts int64) int64     { return int64(time.Unix(ts, 0).Day()) }
func Hour(ts int64) int64    { return int64(time.Unix(ts, 0).Hour()) }
func Minute(ts int64) int64  { return int64(time.Unix(ts, 0).Minute()) }
func Second(ts int64) int64  { return int64(time.Unix(ts, 0).Second()) }
func Weekday(ts int64) int64 { return int64(time.Unix(ts, 0).Weekday()) }
func YearDay(ts int64) int64 { return int64(time.Unix(ts, 0).YearDay()) }
func Add(ts, seconds int64) int64 {
	return time.Unix(ts, 0).Add(time.Duration(seconds) * time.Second).Unix()
}
func Sub(a, b int64) int64 { return int64(time.Unix(a, 0).Sub(time.Unix(b, 0)).Seconds()) }
func Since(ts int64) int64 { return int64(time.Since(time.Unix(ts, 0)).Seconds()) }
