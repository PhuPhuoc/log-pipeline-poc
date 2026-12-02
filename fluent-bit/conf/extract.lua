-- Keep only records whose raw log contains LOG_PREFIX (literal,
-- case-insensitive, anywhere in the line), then extract workflow fields from
-- the JS-object-style block. Missing fields are left absent; unrelated records
-- that match the prefix still pass.

local prefix = os.getenv("LOG_PREFIX") or ""
local print_records = (os.getenv("PRINT_RECORDS") or "true") ~= "false"

local function matches(log)
    if prefix == "" then
        return true
    end
    return string.find(string.lower(log), string.lower(prefix), 1, true) ~= nil
end

local function trim(value)
    return (value:gsub("^%s+", ""):gsub("%s+$", ""))
end

local function quoted(text, key)
    local value = text:match(key .. ":%s*'([^']+)'")
    if value then
        return trim(value)
    end
    return nil
end

function extract(tag, timestamp, record)
    local log = record["log"]
    if type(log) ~= "string" then
        return -1, timestamp, record
    end
    if not matches(log) then
        return -1, timestamp, record
    end

    local modified = false
    local fields = {
        workflowId = "workflowId",
        runId = "workflowRunId",
        taskQueue = "taskQueue",
        workflowType = "workflowType",
    }

    for field, key in pairs(fields) do
        if record[field] == nil then
            local value = quoted(log, key)
            if value and value ~= "" then
                record[field] = value
                modified = true
            end
        end
    end

    if record["cause"] == nil then
        local cause = log:match("error:%s*Error:%s*([^\n]+)")
        if cause then
            cause = trim(cause)
            if cause ~= "" then
                record["cause"] = cause
                modified = true
            end
        end
    end

    if print_records then
        print(string.format(
            "[collected] %s [%s] %s app=%s host=%s workflowId=%s\n%s",
            record["@timestamp"] or record["time"] or "-", record["level"] or "-", record["message"] or "-",
            os.getenv("APP_NAME") or "-", os.getenv("HOST_NAME") or "-",
            record["workflowId"] or "-", log))
        io.flush()
    end

    if modified then
        return 2, timestamp, record
    end
    return 0, timestamp, record
end
