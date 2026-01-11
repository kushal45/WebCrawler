-- 001_initial_schema.sql

-- Jobs Table: Tracks the high-level crawl request
CREATE TABLE IF NOT EXISTS jobs (
    id UUID PRIMARY KEY,
    seed_url TEXT NOT NULL,
    max_depth INTEGER NOT NULL,
    status TEXT NOT NULL, -- pending, running, completed, failed
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Pages Table: Tracks every URL visited
-- We call this the "Visited Frontier"
CREATE TABLE IF NOT EXISTS pages (
    url_hash TEXT PRIMARY KEY, -- Simple deterministic ID (e.g. MD5/SHA256 of normalized URL)
    url TEXT NOT NULL,
    job_id UUID NOT NULL REFERENCES jobs(id),
    status_code INTEGER,
    title TEXT,
    local_path TEXT, -- Where the HTML file is stored on disk
    links_count INTEGER,
    crawled_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Index for fast lookups by Job
CREATE INDEX IF NOT EXISTS idx_pages_job_id ON pages(job_id);
