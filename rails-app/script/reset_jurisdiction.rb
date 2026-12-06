# Remove one jurisdiction's deals from the development database before a shadow replay.
#   bin/rails runner script/reset_jurisdiction.rb CA
code = ARGV.fetch(0).upcase
count = 0
Deal.where(jurisdiction_code: code).find_each do |deal|
  deal.destroy!
  count += 1
end
puts "removed #{count} #{code} deals"
