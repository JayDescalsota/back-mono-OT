package graph

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/clinicmanager/graph/model"
	bookingdb "github.com/clinicmanager/services/booking/db"
	bookingmodel "github.com/clinicmanager/services/booking/graph/model"
	notificationdb "github.com/clinicmanager/services/notification/db"
	sharedctx "github.com/clinicmanager/shared/context"
)

const dashboardActivityLimit = 6

// buildDashboardSummary assembles the active branch's overview in one pass.
// Day boundaries are resolved in the branch timezone so "today", the weekly
// bars and the appointment table agree with the clinic's wall clock.
func (r *queryResolver) buildDashboardSummary(ctx context.Context) (*model.DashboardSummary, error) {
	tc := sharedctx.FromContext(ctx)
	if tc.BranchID == "" {
		return nil, fmt.Errorf("missing branch context")
	}

	timezone := "UTC"
	branch, err := r.TenantService.GetBranchByID(ctx, tc.BranchID)
	if err != nil {
		return nil, err
	}
	if branch != nil && branch.Timezone != "" {
		timezone = branch.Timezone
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		location = time.UTC
		timezone = "UTC"
	}

	now := time.Now().In(location)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	tomorrowStart := todayStart.AddDate(0, 0, 1)
	weekStart := todayStart.AddDate(0, 0, -6)

	weekStartParam := weekStart.UTC().Format(time.RFC3339)
	weekEndParam := tomorrowStart.UTC().Format(time.RFC3339)
	branchID := tc.BranchID
	appointments, err := r.BookingService.GetAppointments(ctx, bookingmodel.AppointmentsFilter{
		BranchID:       &branchID,
		ScheduledStart: &weekStartParam,
		ScheduledEnd:   &weekEndParam,
	})
	if err != nil {
		return nil, err
	}

	dayCounts := make(map[string]int, 7)
	weekDays := make([]*model.DashboardDayCount, 0, 7)
	for day := weekStart; day.Before(tomorrowStart); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		dayCounts[key] = 0
		weekDays = append(weekDays, &model.DashboardDayCount{Date: key})
	}

	todayAppointments := make([]*bookingdb.BunAppointment, 0)
	for _, appointment := range appointments {
		status := strings.ToUpper(appointment.Status)
		if status == "CANCELLED" || status == "RESCHEDULED" {
			continue
		}
		start := appointment.StartAt.In(location)
		key := start.Format("2006-01-02")
		if _, ok := dayCounts[key]; ok {
			dayCounts[key]++
		}
		if !start.Before(todayStart) && start.Before(tomorrowStart) {
			todayAppointments = append(todayAppointments, appointment)
		}
	}
	for _, day := range weekDays {
		day.Count = dayCounts[day.Date]
	}
	sort.Slice(todayAppointments, func(i, j int) bool {
		return todayAppointments[i].StartAt.Before(todayAppointments[j].StartAt)
	})

	totalPatients, activePatients, err := r.PatientService.CountPatients(ctx)
	if err != nil {
		return nil, err
	}

	unreadNotifications := 0
	recentActivity := make([]*notificationdb.BunNotification, 0, dashboardActivityLimit)
	if sharedctx.UserIDFromCtx(ctx) != "" {
		unreadNotifications, err = r.NotificationService.UnreadCount(ctx)
		if err != nil {
			return nil, err
		}
		recentActivity, err = r.NotificationService.List(ctx, false, dashboardActivityLimit)
		if err != nil {
			return nil, err
		}
	}

	return &model.DashboardSummary{
		Timezone:            timezone,
		TotalPatients:       totalPatients,
		ActivePatients:      activePatients,
		AppointmentsToday:   len(todayAppointments),
		UnreadNotifications: unreadNotifications,
		WeeklyAppointments:  weekDays,
		TodayAppointments:   todayAppointments,
		RecentActivity:      recentActivity,
	}, nil
}
