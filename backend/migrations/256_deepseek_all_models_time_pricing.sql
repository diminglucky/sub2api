-- DeepSeek pricing is peak/off-peak for every model. Keep provider-native
-- Asia/Shanghai windows (09:00-12:00 and 14:00-18:00, weekdays only) on every
-- channel pricing row, including models that previously had no time_pricing.
UPDATE channel_model_pricing
SET time_pricing = jsonb_build_object(
        'timezone', 'Asia/Shanghai',
        'weekdays_only', TRUE,
        'periods', '[{"start_time":"09:00","end_time":"12:00","multiplier":2},{"start_time":"14:00","end_time":"18:00","multiplier":2}]'::jsonb
    ),
    updated_at = NOW()
WHERE platform = 'deepseek'
  AND (time_pricing IS NULL OR jsonb_typeof(time_pricing) <> 'object');

UPDATE channel_model_pricing
SET time_pricing = jsonb_set(time_pricing, '{weekdays_only}', 'true'::jsonb, TRUE),
    updated_at = NOW()
WHERE platform = 'deepseek'
  AND jsonb_typeof(time_pricing) = 'object'
  AND COALESCE((time_pricing->>'weekdays_only')::boolean, FALSE) = FALSE;