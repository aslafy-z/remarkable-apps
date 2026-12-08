package main

import "io"

func ioPipe() (*io.PipeReader, *io.PipeWriter) { return io.Pipe() }
