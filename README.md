# Simple tool to submit a JDF file

I needed to do some testing with JDF files and needed something to submit the JDF. This is nothing fancy, just take a JDF file, wrap it in the required JMF message and send to a JDF endpoint.

It does only send the JDF file, it does not send both a JDF file and the data file, so your JDF should contain a `<FileSpec MimeType="application/pdf" URL="https://server/filename.pdf"/>` so that the printer can download the file for printing.

I have only tested this on a CPP PrismaSync 

## Usage

`jdf-submit -url http://printer:8010 -jdf sample.jdf`

## Build

`go build -o jdf-submit`

## TODO

- Extend so that it can build a JMF message that contains the print file as well as the JDF.
- Better error handling an a `-verbose` option that displays more information.