ALTER TABLE audio_transcripts ADD COLUMN IF NOT EXISTS task_id TEXT NOT NULL DEFAULT '';
ALTER TABLE audio_transcripts ADD COLUMN IF NOT EXISTS error_message TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS audio_transcripts_task ON audio_transcripts(task_id) WHERE task_id <> '';

-- Only committed task transitions may publish an output, including cancellation and lease expiry.
CREATE OR REPLACE FUNCTION studio_publish_task_output() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.slot_code='editor.render_mp4' THEN
    IF TG_OP='INSERT' THEN
      UPDATE editor_projects SET last_render_task_id=NEW.id, last_render_url='', updated_at=now()
        WHERE workspace_id=NEW.workspace_id AND id=NEW.payload_json->'extra'->>'project_id';
    ELSIF NEW.status='succeeded' THEN
      UPDATE editor_projects SET last_render_url=NEW.result_json->>'media_url', updated_at=now()
        WHERE workspace_id=NEW.workspace_id AND last_render_task_id=NEW.id;
    END IF;
  ELSIF NEW.slot_code='audio.tts_clone' AND (TG_OP='INSERT' OR NEW.status='succeeded') THEN
    UPDATE audio_dubbing_projects p
       SET lines_json=(SELECT jsonb_agg(
         CASE WHEN line->>'id'=NEW.payload_json->'extra'->>'line_id' THEN
           CASE WHEN TG_OP='INSERT' THEN (line - 'output_url') || jsonb_build_object('output_task_id',NEW.id)
                WHEN line->>'output_task_id'=NEW.id THEN line || jsonb_build_object('output_url',NEW.result_json->>'media_url')
                ELSE line END
         ELSE line END ORDER BY ord)
         FROM jsonb_array_elements(p.lines_json) WITH ORDINALITY AS lines(line,ord)), updated_at=now()
     WHERE p.workspace_id=NEW.workspace_id AND p.id=NEW.payload_json->'extra'->>'dubbing_project_id'
       AND jsonb_array_length(p.lines_json)>0;
  ELSIF NEW.slot_code='audio.asr_transcribe' AND TG_OP='UPDATE' THEN
    UPDATE audio_transcripts SET
      status=CASE WHEN NEW.status='succeeded' THEN 'ready'
                  WHEN NEW.status IN ('cancelled','failed') THEN 'failed'
                  WHEN NEW.status='queued' THEN 'queued' ELSE 'processing' END,
      segments_json=CASE WHEN NEW.status='succeeded' THEN NEW.result_json->'segments' ELSE segments_json END,
      error_message=CASE WHEN NEW.status='cancelled' THEN '已取消' ELSE NEW.error_message END,
      updated_at=now()
      WHERE task_id=NEW.id AND workspace_id=NEW.workspace_id;
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS studio_task_output ON ai_tasks;
CREATE TRIGGER studio_task_output AFTER INSERT OR UPDATE OF status ON ai_tasks
FOR EACH ROW EXECUTE FUNCTION studio_publish_task_output();
