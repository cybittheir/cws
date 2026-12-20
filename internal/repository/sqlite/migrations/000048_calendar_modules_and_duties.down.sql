DROP INDEX IF EXISTS idx_duty_history_company_id;
DROP TABLE IF EXISTS duty_history;

DROP INDEX IF EXISTS idx_duty_assignments_employee;
DROP INDEX IF EXISTS idx_duty_assignments_company_dates;
DROP TABLE IF EXISTS duty_assignments;

ALTER TABLE company_settings DROP COLUMN duties_enabled;
ALTER TABLE company_settings DROP COLUMN meeting_room_booking_enabled;
ALTER TABLE company_settings DROP COLUMN car_booking_enabled;
