
CREATE INDEX case_metadata_markers ON source_metadata(source_id,cursor)
    WHERE strpos(attributes,'"@upstream"')>0 OR strpos(attributes,'"@case"')>0;

CREATE INDEX access_obligations ON source_obligations(space_id,source_id,document_id)
    WHERE revision='' AND attempt LIKE 'access:%';
