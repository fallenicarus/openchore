-- Approved requests keep their points: the ledger rows stay.
DROP TABLE behaviour_requests;
ALTER TABLE users DROP COLUMN behaviours_visible;
