package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/service"
)

func TestAutopilotPlansForScope_QuietHoursDeferral(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load tz: %v", err)
	}
	quiet := service.CheckinQuietHours{
		Enabled:  true,
		Start:    "23:00",
		End:      "08:00",
		Timezone: "Asia/Shanghai",
	}

	t.Run("daily 02:00 defers to 08:00 and runs exactly once", func(t *testing.T) {
		cache := newAutopilotScheduleCache()
		scope := Scope{Kind: ScopeKindAutopilotTrigger, ID: "trig-daily-2am"}
		cache.replace(map[string]autopilotTriggerConfig{
			scope.ID: {
				TriggerID:      scope.ID,
				CronExpression: "0 2 * * *",
				Timezone:       "Asia/Shanghai",
				CreatedAt:      time.Date(2026, 12, 22, 10, 0, 0, 0, loc).UTC(),
				QuietHours:     quiet,
			},
		})
		planner := autopilotPlansForScope(cache, 0)

		// At 02:00 CST (inside quiet hours): must not fire.
		plans, err := planner(context.Background(), scope, time.Date(2026, 12, 23, 2, 0, 0, 0, loc).UTC(), LatestPlanInfo{})
		if err != nil {
			t.Fatalf("plan at 02:00: %v", err)
		}
		if len(plans) != 0 {
			t.Fatalf("at 02:00 inside quiet hours: got %v, want 0 plans", plans)
		}

		// At 07:59 CST (still inside quiet hours): must not fire.
		plans, err = planner(context.Background(), scope, time.Date(2026, 12, 23, 7, 59, 0, 0, loc).UTC(), LatestPlanInfo{})
		if err != nil {
			t.Fatalf("plan at 07:59: %v", err)
		}
		if len(plans) != 0 {
			t.Fatalf("at 07:59 inside quiet hours: got %v, want 0 plans", plans)
		}

		// At 08:00 CST (quiet window ends): must emit exactly 1 deferred plan at 08:00 CST.
		wantPlan := time.Date(2026, 12, 23, 8, 0, 0, 0, loc).UTC()
		plans, err = planner(context.Background(), scope, wantPlan, LatestPlanInfo{})
		if err != nil {
			t.Fatalf("plan at 08:00: %v", err)
		}
		if len(plans) != 1 || !plans[0].Equal(wantPlan) {
			t.Fatalf("at 08:00 quiet end: got %v, want [%s]", plans, wantPlan.In(loc))
		}

		// At 08:01 CST after 08:00 plan already ran: must not fire a second time.
		plans, err = planner(context.Background(), scope, time.Date(2026, 12, 23, 8, 1, 0, 0, loc).UTC(), LatestPlanInfo{
			Found:    true,
			PlanTime: wantPlan,
		})
		if err != nil {
			t.Fatalf("plan at 08:01: %v", err)
		}
		if len(plans) != 0 {
			t.Fatalf("at 08:01 after running: got %v, want 0 plans", plans)
		}
	})

	t.Run("trigger created after 02:00 inside quiet hours waits for next day", func(t *testing.T) {
		cache := newAutopilotScheduleCache()
		scope := Scope{Kind: ScopeKindAutopilotTrigger, ID: "trig-created-3am"}
		cache.replace(map[string]autopilotTriggerConfig{
			scope.ID: {
				TriggerID:      scope.ID,
				CronExpression: "0 2 * * *",
				Timezone:       "Asia/Shanghai",
				CreatedAt:      time.Date(2026, 12, 23, 3, 0, 0, 0, loc).UTC(),
				QuietHours:     quiet,
			},
		})
		planner := autopilotPlansForScope(cache, 0)

		plans, err := planner(context.Background(), scope, time.Date(2026, 12, 23, 8, 0, 0, 0, loc).UTC(), LatestPlanInfo{})
		if err != nil {
			t.Fatalf("plan at 08:00: %v", err)
		}
		if len(plans) != 0 {
			t.Fatalf("trigger created after 02:00 should not fire same day 08:00, got %v", plans)
		}
	})

	t.Run("hourly and every-minute crons collapse overnight backlog to one 08:00 run", func(t *testing.T) {
		for _, expr := range []string{"0 * * * *", "* * * * *"} {
			cache := newAutopilotScheduleCache()
			scope := Scope{Kind: ScopeKindAutopilotTrigger, ID: "trig-" + expr}
			cache.replace(map[string]autopilotTriggerConfig{
				scope.ID: {
					TriggerID:      scope.ID,
					CronExpression: expr,
					Timezone:       "Asia/Shanghai",
					CreatedAt:      time.Date(2026, 12, 22, 22, 0, 0, 0, loc).UTC(),
					QuietHours:     quiet,
				},
			})
			planner := autopilotPlansForScope(cache, 0)
			lastRun := LatestPlanInfo{
				Found:    true,
				PlanTime: time.Date(2026, 12, 22, 22, 0, 0, 0, loc).UTC(),
			}

			// Quiet at 03:00 CST
			plans, err := planner(context.Background(), scope, time.Date(2026, 12, 23, 3, 0, 0, 0, loc).UTC(), lastRun)
			if err != nil || len(plans) != 0 {
				t.Fatalf("%s at 03:00: plans=%v err=%v, want empty", expr, plans, err)
			}

			// Single catch-up at 08:00 CST
			wantPlan := time.Date(2026, 12, 23, 8, 0, 0, 0, loc).UTC()
			plans, err = planner(context.Background(), scope, wantPlan, lastRun)
			if err != nil || len(plans) != 1 || !plans[0].Equal(wantPlan) {
				t.Fatalf("%s at 08:00: plans=%v err=%v, want [%s]", expr, plans, err, wantPlan.In(loc))
			}
		}
	})
}
