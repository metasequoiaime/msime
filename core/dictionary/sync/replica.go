package sync

import "sort"

const (
	LapseSecs      int64 = 90 * 24 * 60 * 60
	MaxDeviceTable       = 64
	MaxTombstones        = 100_000
)

type Op struct {
	Key  WordKey
	Live bool
	HLC  uint64
}

type DeviceInfo struct {
	Ack     uint64
	Seen    int64
	Retired bool
}

type Replica struct {
	Entries map[WordKey]Record
	Devices map[string]DeviceInfo
}

func (replica *Replica) Merge(op Op, device string, seq uint64) bool {
	if record, ok := replica.Entries[op.Key]; ok && !PendingWins(record, Pending{Live: op.Live, HLC: op.HLC}, device) {
		return false
	}
	if replica.Entries == nil {
		replica.Entries = make(map[WordKey]Record)
	}
	replica.Entries[op.Key] = Record{Live: op.Live, HLC: op.HLC, Device: device, Seq: seq}
	return true
}

func (replica *Replica) Saw(device string, seq uint64, at int64, ack uint64) {
	if replica.Devices == nil {
		replica.Devices = make(map[string]DeviceInfo)
	}
	info := replica.Devices[device]
	if at > info.Seen {
		info.Seen = at
	}
	limit := uint64(0)
	if seq > 0 {
		limit = seq - 1
	}
	if ack > limit {
		ack = limit
	}
	if ack > info.Ack {
		info.Ack = ack
	}
	info.Retired = false
	replica.Devices[device] = info
}

func (replica *Replica) Retire(device string) {
	if info, ok := replica.Devices[device]; ok {
		info.Retired = true
		replica.Devices[device] = info
	}
}

func (replica Replica) LiveCount() int {
	count := 0
	for _, record := range replica.Entries {
		if record.Live {
			count++
		}
	}
	return count
}

func (replica Replica) TombstoneCount() int { return len(replica.Entries) - replica.LiveCount() }

func (replica *Replica) Collect(sealSeq uint64) {
	var reference int64
	for _, info := range replica.Devices {
		if info.Seen > reference {
			reference = info.Seen
		}
	}
	horizon := sealSeq
	found := false
	for _, info := range replica.Devices {
		if !info.Retired && info.Seen >= reference-LapseSecs {
			if !found || info.Ack < horizon {
				horizon = info.Ack
				found = true
			}
		}
	}
	for key, record := range replica.Entries {
		if !record.Live && record.Seq <= horizon {
			delete(replica.Entries, key)
		}
	}
	if replica.TombstoneCount() > MaxTombstones {
		tombstones := make([]struct {
			hlc uint64
			key WordKey
		}, 0, replica.TombstoneCount())
		for key, record := range replica.Entries {
			if !record.Live {
				tombstones = append(tombstones, struct {
					hlc uint64
					key WordKey
				}{record.HLC, key})
			}
		}
		sort.Slice(tombstones, func(i, j int) bool { return tombstones[i].hlc < tombstones[j].hlc })
		for _, tombstone := range tombstones[:len(tombstones)-MaxTombstones] {
			delete(replica.Entries, tombstone.key)
		}
	}
	for device, info := range replica.Devices {
		if info.Retired || info.Seen < reference-2*LapseSecs {
			delete(replica.Devices, device)
		}
	}
	if len(replica.Devices) > MaxDeviceTable {
		table := make([]struct {
			seen   int64
			device string
		}, 0, len(replica.Devices))
		for device, info := range replica.Devices {
			table = append(table, struct {
				seen   int64
				device string
			}{info.Seen, device})
		}
		sort.Slice(table, func(i, j int) bool {
			if table[i].seen != table[j].seen {
				return table[i].seen < table[j].seen
			}
			return table[i].device < table[j].device
		})
		for _, entry := range table[:len(table)-MaxDeviceTable] {
			delete(replica.Devices, entry.device)
		}
	}
}
