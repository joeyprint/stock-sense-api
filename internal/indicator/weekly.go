package indicator

// Weekly joins daily bars into one bar per Monday-to-Friday week; the newest week may be unfinished.
// Each bar's Time must be its trading date at midnight UTC, as daily bars are stored.
func Weekly(days []Bar) []Bar {
	var weeks []Bar
	for index, day := range days {
		if index == 0 || !sameWeek(days[index-1], day) {
			weeks = append(weeks, day)
			continue
		}
		week := &weeks[len(weeks)-1]
		week.High, week.Low = max(week.High, day.High), min(week.Low, day.Low)
		week.Close = day.Close
		week.Volume += day.Volume
	}
	return weeks
}

// sameWeek uses ISO weeks, which do not break at the new year.
func sameWeek(left, right Bar) bool {
	leftYear, leftWeek := left.Time.ISOWeek()
	rightYear, rightWeek := right.Time.ISOWeek()
	return leftYear == rightYear && leftWeek == rightWeek
}
