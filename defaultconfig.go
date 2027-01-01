package main

import "strings"

func defaultConfig() string {
	return strings.Trim(`
[GENERAL]
# Target for handling nzb files - EXECUTE, SABNZBD, NZBGET or SYNOLOGYDLS
# Multiple targets can be separated by commas, e.g. "EXECUTE,SABNZBD"
target = "EXECUTE"
# Let the monkey choose a category. Values are: off, auto, manual, default
# If set to "default", the program will use the category specified for each target.
# If set to "manual", the user will be prompted to choose a category. Only works for targets that have categories (i.e., SABNZBD, NZBGET).
# If set to "auto" the program will automatically choose a category based on the defined rules in section CATEGORIZER.
# If set to "off", the program will not categorize NZBs.
categorize = "off"
# Seconds to wait before ending/closing the window after success (default = 3)
# A zero value will end/close the window immediately. A negative value will keep the window open and ask to press enter to end the program.
success_wait_time = 3
# Seconds to wait before ending/closing the window after an error (default = 10)
# A zero value will end/close the window immediately. A negative value will keep the window open and ask to press enter to end the program.
error_wait_time = -1
# Write debug log (macOS: ~/Library/Logs/nzb-monkey-go.log, Linux: /tmp/nzb-monkey-go.log, Windows: same directory as nzb-monkey-go)
# CAUTION: If debug logging is enabled, the log file contains all NZBLNK information, including passwords where specified, as well as the URLs accessed.
# These URLs may contain sensitive information such as usernames, passwords and/or API keys.
# Inspect the debug log and remove any sensitive information before sharing it with third parties.
debug = false

[EXECUTE]
# Extend password to filename {{password}}
passtofile = true
# Copy password to clipboard
passtoclipboard = false
# Path to save nzb files
# Either an absolute path or a path relative to the user's home directory
nzbsavepath = "./Downloads/nzb"
# Use category subfolders
# Only used if "categorize" is set to "auto" in the GENERAL section
category_folder = false
# Don't execute default programm for .nzb
dontexecute = true
# Save nzb files as compressed zip files
save_as_zip = false
# Delete old NZB files from nzbsavepath
clean_up_enable = false
# NZB files older than x days will be deleted
clean_up_max_age = 2

[SABNZBD]
# SABnzbd Hostname
host = "localhost"
# SABnzbd Port
port = 8080
# Use https
ssl = false
# skip SSL security checks (e.g. for self signed certificates)
skip_check = false
# NZB Key. If GENERAL -> categorize is set to "manual", this must be the API key.
nzbkey = ""
# Basic Auth Username
basicauth_username = ""
# Basic Auth Password
basicauth_password = ""
# Basepath
basepath = ""
# Default Category used if "categorize" is set to "default" in the GENERAL section
category = ""
# Add the nzb paused to the queue
addpaused = false
# Add compression on upload, either "none" or "zip"
compression = "none"

[NZBGET]
# NZBGet Host
host = "localhost"
# NZBGet Port
port = 6789
# Use https
ssl = false
# skip SSL security checks (e.g. for self signed certificates)
skip_check = false
# NZBGet Username
user = ""
# NZBGet Password
pass = ""
# Basepath
basepath = ""
# Default Category used if "categorize" is set to "default" in the GENERAL section
category = ""
# Add the nzb paused to the queue
addpaused = false

[SYNOLOGYDLS]
# Downloadstation Host
host = "localhost"
# Downloadstation Port
port = 5000
# Use https
ssl = false
# skip SSL security checks (e.g. for self signed certificates)
skip_check = false
# Downloadstation Username
user = ""
# Downloadstation Password
pass = ""
# Basepath
basepath = ""

[NZBCheck]
# Don't skip failed nzb
skip_failed = true
# Max missing failed segments
max_missing_segments_percent = 1
# Max missing failed files
max_missing_files = 1
# Use always all Searchengines to find the best NZB but stop once a NZB with 100% completeness has been found.
best_nzb = true

[CATEGORIZER]
# Only used if "categorize" is set to "auto" in the GENERAL section
# The keys represent the category names and the values are the regex patterns to match NZB titles against
# Please uncomment the following lines
# series = "(s\d+e\d+|s\d+ complete)"
# movies = "(x264|xvid|bluray|720p|1080p|untouched)"

[INDEXER]
# Use date for searching if supported by the indexer (default = false)
# This will also skip NZBIndex & Binsearch if the date is beyond the retention period of these indexers (400 days)
use_date = true
# The plus/minus date range to consider when searching by date (in days). 0 will only consider the exact date. (default = 0)
date_range = 1
# Merge results from the same poster (default = false)
merge_same_poster_results = true
# Prompt for multiple results if the indexer returns more than one result (default = false)
prompt_for_multiple_results = true

[SEARCHENGINES]
# Set values between 0-9
# 0 = disabled; 1-9 = enabled; 1-9 are also the order in which the search engines are used
# More than 1 server with the same order number is allowed
# Enable NZBIndex
nzbindex = 1
# Enable NZBKing
nzbking = 2
# Enable Binsearch
binsearch = 3
# Enable Easynews Search (settings for the Easynews search required)
easynews = 4
# Enable nzb direct search (settings for the nzb direct search required)
directsearch = 5

# Settings for the Easynews search
[EASYNEWS]
# Your Easynews username
username = ""
# Your Easynews password
password = ""
# Only search in subject instead of using keyword search
# (may be more accurate in some cases but will not find "obfuscated" uploads, default = false)
subject_search_only = false
# Use oldest result instead of newest result (default = false)
oldest_result = false

# Settings for the NZBKing search
[NZBKING]
# Your NZBKing user name
username = ""
# Your NZBKing password
password = ""

# Settings for the nzb direct search
[DIRECTSEARCH]
# Your usenet server host name
host = "news-eu.newshosting.com"
# Your usenet server port number
port = 119
# Use SSL
ssl = false
# Your usenet account username
username = ""
# Your usenet account password
password = ""
# Number of connections to use for the overview requests (default = 20)
connections = 20
# Number of hours to search backward from the provided date (default = 12)
hours = 12
# Number of hours to search forward from the provided date (default = 12)
forward_hours = 12
# Number of articles to read per overview request (default = 20000)
step = 20000
# Timeout in seconds for overview requests (default = 5)
overview_timeout = 5
# Number of retries for overview requests (default = 3)
overview_retries = 3
# Skip direct search when using best_nzb and a good NZB file has already been found
skip = true
# Search only in the first group if several groups are provided
# (the chance to get different results in different groups is virtually 0)
first_group_only = false
# Use ANSI codes for progress bar output
use_ansi_codes = true
# Show counter for progress bar
show_counter = true
# Only allow one instance of the direct search to run at the same time
# (prevents too many connection errors if more than one search is started at the same time)
one_instance_only = true
`, "\n")
}
