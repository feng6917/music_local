package tags

// DataFolders 与 data 目录下首级子目录一致；曲目标签由扫描根据相对路径首段写入。
var DataFolders = []string{"儿歌", "90年代", "故事"}

func IsKnownFolder(name string) bool {
	for _, t := range DataFolders {
		if t == name {
			return true
		}
	}
	return false
}
