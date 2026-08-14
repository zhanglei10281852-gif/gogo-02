package pricing

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"venue-booking-admin/internal/models"
)

// floorCapFixture 建一个基础价 100 的场馆，绑定两条记录：
//   - 一条只设保底 80 / 封顶 120、不关联任何定价规则的绑定（rule_id 为空）
//   - 一条「9-11 点早场 5 折」的时段规则绑定
func floorCapFixture(t *testing.T) (*Engine, models.Venue) {
	t.Helper()

	db := setupTestDB(t)
	engine := NewEngine(db)

	venue := models.Venue{
		Name: "全民健身中心篮球馆", SportType: "basketball",
		Capacity: 100, HourlyPrice: 100,
		OpenHour: 8, CloseHour: 22, Status: "open",
	}
	db.Create(&venue)

	morningConfig, _ := json.Marshal(models.TimeSlotConfig{StartHour: 9, EndHour: 11})
	morningRule := models.PricingRule{
		Name: "早场5折", RuleType: models.RuleTypeTimeSlot,
		Operator: models.OperatorMultiply, Value: 0.5,
		IsActive: true, Config: string(morningConfig),
	}
	db.Create(&morningRule)

	db.Create(&models.VenuePricingBinding{
		VenueID: venue.ID, RuleID: nil,
		Priority: 0, IsActive: true,
		MinPrice: 80, MaxPrice: 120,
	})
	db.Create(&models.VenuePricingBinding{
		VenueID: venue.ID, RuleID: pUint(morningRule.ID),
		Priority: 90, IsActive: true,
	})

	return engine, venue
}

// TestCalculatePriceWithFloorCapOnlyBinding 断言「只设保底封顶、不绑定规则」的绑定
// 可以正常参与查价：查价必须返回结果而不是失败，保底价生效并标记触底。
func TestCalculatePriceWithFloorCapOnlyBinding(t *testing.T) {
	engine, venue := floorCapFixture(t)

	result, err := engine.CalculatePrice(PriceQuery{
		VenueID:   venue.ID,
		BookDate:  "2026-06-23",
		StartHour: 9,
		EndHour:   11,
	})

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, 100.0, result.BasePrice)
	assert.Equal(t, 80.0, result.MinPrice)
	assert.Equal(t, 120.0, result.MaxPrice)
	assert.Equal(t, 80.0, result.FinalPrice)
	assert.True(t, result.IsMinLimited)
	assert.Equal(t, 160.0, result.TotalAmount)
	assert.Len(t, result.AppliedRules, 1)
	assert.Equal(t, "早场5折", result.AppliedRules[0].RuleName)
}

// TestLockPriceWithFloorCapOnlyBinding 断言锁价链路在存在「只设保底封顶」的绑定时同样可用。
func TestLockPriceWithFloorCapOnlyBinding(t *testing.T) {
	engine, venue := floorCapFixture(t)
	lockSvc := NewLockService(engine.db, engine)

	lock, err := lockSvc.LockPrice(PriceQuery{
		VenueID:   venue.ID,
		BookDate:  "2026-06-23",
		StartHour: 9,
		EndHour:   11,
	}, "127.0.0.1")

	assert.NoError(t, err)
	assert.NotNil(t, lock)
	assert.Equal(t, 80.0, lock.LockedPrice)
	assert.Equal(t, 160.0, lock.LockedAmount)
}

// TestSimulateDayPriceWithFloorCapOnlyBinding 断言调价模拟在存在「只设保底封顶」的绑定时
// 仍能给出完整的一天价格曲线。
func TestSimulateDayPriceWithFloorCapOnlyBinding(t *testing.T) {
	engine, venue := floorCapFixture(t)

	hourPrices, err := engine.SimulateDayPrice(venue.ID, "2026-06-23", 0.5, "")
	assert.NoError(t, err)
	assert.Len(t, hourPrices, 14)
	for _, hp := range hourPrices {
		assert.GreaterOrEqual(t, hp.Price, 80.0)
		assert.LessOrEqual(t, hp.Price, 120.0)
	}
}
