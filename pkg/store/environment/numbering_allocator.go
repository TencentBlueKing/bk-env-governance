package environment

import (
	"sort"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// numberGap 表示单个号段内部的一段连续空闲正整数闭区间 [Start, End]。
type numberGap struct {
	RangeID string
	Start   int64
	End     int64
}

func (g numberGap) Length() int64 {
	if g.End < g.Start {
		return 0
	}
	return g.End - g.Start + 1
}

type occupiedInterval struct {
	start int64
	end   int64
}

func collectClampedIntervals(
	rangeStart, rangeEnd int64,
	items []occupiedInterval,
) []occupiedInterval {
	clamped := make([]occupiedInterval, 0, len(items))
	for _, iv := range items {
		if iv.end < iv.start || iv.end < rangeStart || iv.start > rangeEnd {
			continue
		}
		s := iv.start
		e := iv.end
		if s < rangeStart {
			s = rangeStart
		}
		if e > rangeEnd {
			e = rangeEnd
		}
		clamped = append(clamped, occupiedInterval{start: s, end: e})
	}
	sort.Slice(clamped, func(i, j int) bool {
		if clamped[i].start != clamped[j].start {
			return clamped[i].start < clamped[j].start
		}
		return clamped[i].end < clamped[j].end
	})
	return clamped
}

func mergedIntervalCount(sorted []occupiedInterval) int64 {
	if len(sorted) == 0 {
		return 0
	}
	var total int64
	curStart, curEnd := sorted[0].start, sorted[0].end
	for i := 1; i < len(sorted); i++ {
		iv := sorted[i]
		if iv.start <= curEnd+1 {
			if iv.end > curEnd {
				curEnd = iv.end
			}
			continue
		}
		total += curEnd - curStart + 1
		curStart, curEnd = iv.start, iv.end
	}
	total += curEnd - curStart + 1
	return total
}

// computeRangeStats 根据号段边界、活跃绑定与冷却期记录，计算号段的空闲连续区间及实时容量统计。
// 函数只统计落在闭区间 [r.StartNumber, r.EndNumber] 内的占用，不会跨号段拼接空闲连续区间。
func computeRangeStats(
	r *model.EnvironmentNumberRange,
	bindings []*model.EnvironmentNumberBinding,
	cooling []*model.EnvironmentNumberBindingHistory,
) (NumberRangeOverview, []numberGap) {
	if r == nil {
		return NumberRangeOverview{}, nil
	}
	total := r.TotalCount()
	if total <= 0 {
		return NumberRangeOverview{Range: r}, nil
	}

	rawActive := make([]occupiedInterval, 0, len(bindings))
	for _, b := range bindings {
		if b == nil || b.Count <= 0 {
			continue
		}
		rawActive = append(rawActive, occupiedInterval{
			start: b.FirstNumber,
			end:   b.FirstNumber + int64(b.Count) - 1,
		})
	}
	activeSorted := collectClampedIntervals(r.StartNumber, r.EndNumber, rawActive)
	allocated := mergedIntervalCount(activeSorted)

	rawAll := make([]occupiedInterval, 0, len(activeSorted)+len(cooling))
	rawAll = append(rawAll, activeSorted...)
	for _, h := range cooling {
		if h == nil || h.Count <= 0 {
			continue
		}
		rawAll = append(rawAll, occupiedInterval{
			start: h.FirstNumber,
			end:   h.FirstNumber + int64(h.Count) - 1,
		})
	}
	allSorted := collectClampedIntervals(r.StartNumber, r.EndNumber, rawAll)

	// 合并活跃与冷却占用区间，提取中间所有真正立即可分配的空闲连续区间。
	var (
		gaps          []numberGap
		totalOccupied int64
		maxContiguous int64
		cursor        = r.StartNumber
	)
	for _, iv := range allSorted {
		if iv.end < cursor {
			continue
		}
		if iv.start > cursor {
			gap := numberGap{
				RangeID: r.RangeID,
				Start:   cursor,
				End:     iv.start - 1,
			}
			gaps = append(gaps, gap)
			if l := gap.Length(); l > maxContiguous {
				maxContiguous = l
			}
		}
		effStart := iv.start
		if effStart < cursor {
			effStart = cursor
		}
		totalOccupied += iv.end - effStart + 1
		cursor = iv.end + 1
	}
	if cursor <= r.EndNumber {
		gap := numberGap{
			RangeID: r.RangeID,
			Start:   cursor,
			End:     r.EndNumber,
		}
		gaps = append(gaps, gap)
		if l := gap.Length(); l > maxContiguous {
			maxContiguous = l
		}
	}

	coolingCount := totalOccupied - allocated
	if coolingCount < 0 {
		coolingCount = 0
	}
	remaining := total - totalOccupied
	if remaining < 0 {
		remaining = 0
	}

	return NumberRangeOverview{
		Range:                  r,
		TotalCount:             total,
		AllocatedCount:         allocated,
		CoolingCount:           coolingCount,
		RemainingCount:         remaining,
		MaxContiguousAvailable: maxContiguous,
	}, gaps
}

// computeSpaceStats 汇总空间内全部号段的实时容量统计，并返回所有已启用号段的立即可用空闲区间列表。
func computeSpaceStats(
	ranges []*model.EnvironmentNumberRange,
	bindings []*model.EnvironmentNumberBinding,
	cooling []*model.EnvironmentNumberBindingHistory,
) ([]NumberRangeOverview, SpaceNumberingSummary, []numberGap) {
	rangeOverviews := make([]NumberRangeOverview, 0, len(ranges))
	var (
		summary     SpaceNumberingSummary
		enabledGaps []numberGap
	)

	for _, r := range ranges {
		if r == nil {
			continue
		}
		ro, gaps := computeRangeStats(r, bindings, cooling)
		rangeOverviews = append(rangeOverviews, ro)

		summary.TotalCount += ro.TotalCount
		summary.AllocatedCount += ro.AllocatedCount
		summary.CoolingCount += ro.CoolingCount
		if r.Enabled {
			summary.RemainingCount += ro.RemainingCount
			if ro.MaxContiguousAvailable > summary.MaxContiguousAvailable {
				summary.MaxContiguousAvailable = ro.MaxContiguousAvailable
			}
			enabledGaps = append(enabledGaps, gaps...)
		}
	}

	return rangeOverviews, summary, enabledGaps
}

// selectBestFitGap 从已启用号段的空闲连续区间中，按 Best-Fit 策略选择分配目标：
//  1. 过滤出长度不小于 requestedCount 的空闲连续区间；
//  2. 优先选择长度最小的区间，避免小请求切碎大块连续区间；
//  3. 长度相同时选择起始编号最小的区间，保证结果紧凑且确定。
//
// 函数同时返回所有启用号段中的最大连续可用长度，用于容量不足时生成明确错误提示。
func selectBestFitGap(enabledGaps []numberGap, requestedCount int64) (*numberGap, int64) {
	var (
		best          *numberGap
		maxContiguous int64
	)
	for i := range enabledGaps {
		g := enabledGaps[i]
		length := g.Length()
		if length > maxContiguous {
			maxContiguous = length
		}
		if length < requestedCount {
			continue
		}
		if best == nil ||
			length < best.Length() ||
			(length == best.Length() && g.Start < best.Start) {
			candidate := g
			best = &candidate
		}
	}
	return best, maxContiguous
}
