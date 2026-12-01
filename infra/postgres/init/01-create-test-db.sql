-- Runs once, when the dev postgres volume is first created.
-- The Go tests use this database as their "maintenance" connection and create
-- throw-away databases next to it (see services/api/internal/testutil).
CREATE DATABASE bdshop_test;
