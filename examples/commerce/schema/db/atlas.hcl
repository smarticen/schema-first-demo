env "local" {
  src = "file://schema.sql"
  dev = "sqlite://file?mode=memory&_fk=1"
  migration {
    dir = "file://migrations"
  }
}
