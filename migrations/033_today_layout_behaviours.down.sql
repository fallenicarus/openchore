-- Keep the points: behaviour rows become plain admin adjustments, then the
-- reason CHECK goes back to what it was.
UPDATE point_transactions SET reason = 'admin_adjust', reference_id = NULL WHERE reason = 'behaviour';
PRAGMA writable_schema = ON;
UPDATE sqlite_schema
   SET sql = replace(sql, '''goal_break'', ''behaviour''', '''goal_break''')
 WHERE type = 'table' AND name = 'point_transactions';
PRAGMA writable_schema = RESET;

DROP TABLE behaviours;
ALTER TABLE users DROP COLUMN today_layout;
