package num

func Fill(g func([]func())) { fs := make([]func(), 1); g(fs); fs[0]() }
