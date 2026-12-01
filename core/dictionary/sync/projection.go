package sync

// ProjectionCounts 汇总状态页需要的共享词条数和待应用数。
func ProjectionCounts(records map[WordKey]Record, pending map[WordKey]Pending, applied map[WordKey]struct{}, device string) (liveWords, pendingApply int) {
	for _, record := range records {
		if record.Live {
			liveWords++
		}
	}
	if applied == nil {
		return liveWords, 0
	}
	keys := make(map[WordKey]struct{}, len(records)+len(pending)+len(applied))
	for key := range records {
		keys[key] = struct{}{}
	}
	for key := range pending {
		keys[key] = struct{}{}
	}
	for key := range applied {
		keys[key] = struct{}{}
	}
	for key := range keys {
		record, hasRecord := records[key]
		pendingValue, hasPending := pending[key]
		live := EffectiveLive(record, hasRecord, pendingValue, hasPending, device)
		_, wasApplied := applied[key]
		if live != wasApplied {
			pendingApply++
		}
	}
	return liveWords, pendingApply
}
