import sys

with open(sys.argv[1], 'r', encoding='utf-8') as f:
    content = f.read()

# RenameProject after SetAspectRatio
marker1 = 'func (s *Store) GetProject'
idx1 = content.index(marker1)
before = content[:idx1]

add = '''
func (s *Store) RenameProject(id int64, name string) error {
	_, err := s.db.Exec("UPDATE projects SET name=? WHERE id=?", name, id)
	return err
}

func (s *Store) DeleteProject(id int64) error {
	_, err := s.db.Exec("DELETE FROM projects WHERE id=?", id)
	return err
}

'''

content = before + add + content[idx1:]

with open(sys.argv[1], 'w', encoding='utf-8') as f:
    f.write(content)
print('done')
